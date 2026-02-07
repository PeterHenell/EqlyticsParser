using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography.X509Certificates;
using System.Threading;
using System.Threading.Tasks;
using System.Threading.Tasks.Dataflow;
using App.Pipelines.Consumers;
using App.Pipelines.MiddleLayer;
using App.Pipelines.Producers;
using App.Pipelines.Transformers;
using ParseService.Model;
using ParseService.Services.RaidServices;
using Services.Parsing;

namespace App.Pipelines
{
    public class PlayerActionPipeline
    {
        public static void RunAsPlayerConsumer(string playerName, ILogSource source, IPlayerActionConsumer consumer, int batchSize, RoosterService roosterService, CancellationToken cancellationToken)
        {
            var actorFixer = new FixActors(playerName);
            var afkmeasurer = new AFKMeasure();
            var markPlayerActions = new MarkPlayerActions(roosterService);

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 16, BoundedCapacity = DataflowBlockOptions.Unbounded };

            var readLines = new TransformManyBlock<bool, string>(_ => source.Read(cancellationToken), dataflowBlockOptions);
            var actionParserBlock = new TransformBlock<string, PlayerAction>(ActionParser.Parse, dataflowBlockOptions);
            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(actorFixer.FixActorAndTarget, dataflowBlockOptions);
            var markActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(markPlayerActions.MarkIsPlayer, dataflowBlockOptions);
            var secondsSinceLastActionBlock = new TransformBlock<PlayerAction, PlayerAction>(afkmeasurer.Update, dataflowBlockOptions);
            //var updateRaidRoosterBlock = new TransformBlock<PlayerAction, PlayerAction>(RaidRooster.Update, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var playerActionConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);

            // Timer to trigger batch flush periodically (every 5 seconds) so we don't wait for full batches
            var batchFlushTimer = new Timer(_ => 
            {
                batchActions.TriggerBatch();
            }, null, TimeSpan.FromSeconds(5), TimeSpan.FromSeconds(5));

            readLines.LinkTo(actionParserBlock, linkOptions);
            // filter only to include succeded parses
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            // failed parses get sunk into /dev/nul
            actionParserBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            fixActorsBlock.LinkTo(markActorsBlock, linkOptions);
            markActorsBlock.LinkTo(secondsSinceLastActionBlock, linkOptions);
            secondsSinceLastActionBlock.LinkTo(assignCombatId, linkOptions);
            assignCombatId.LinkTo(assignSequenceID, linkOptions);
            assignSequenceID.LinkTo(batchActions, linkOptions);
            
            batchActions.LinkTo(playerActionConsumer, linkOptions);

            readLines.Post(true);

            // Wait for cancellation, then complete the pipeline
            try
            {
                cancellationToken.WaitHandle.WaitOne();
            }
            catch (ObjectDisposedException)
            {
                // Token was disposed, pipeline is stopping
            }
            finally
            {
                batchFlushTimer.Dispose();
                
                // Trigger final batch flush and complete the pipeline
                batchActions.TriggerBatch();
                readLines.Complete();
                
                // Wait for completion with a timeout
                try
                {
                    playerActionConsumer.Completion.Wait(TimeSpan.FromSeconds(5));
                }
                catch (AggregateException)
                {
                    // Pipeline completed with errors, ignore
                }
            }
        }
    }
}
