using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography.X509Certificates;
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
        public async Task RunAsPlayerConsumerAsync(string playerName, ILogSource source, IPlayerActionConsumer consumer, int batchSize, RoosterService roosterService)
        {
            var actorFixer = new FixActors(playerName);
            var afkmeasurer = new AFKMeasure();
            var markPlayerActions = new MarkPlayerActions(roosterService);

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 16, BoundedCapacity = DataflowBlockOptions.Unbounded };

            var readLines = new TransformManyBlock<bool, string>(source.Read, dataflowBlockOptions);
            var actionParserBlock = new TransformBlock<string, PlayerAction>(ActionParser.Parse, dataflowBlockOptions);
            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(actorFixer.FixActorAndTarget, dataflowBlockOptions);
            var markActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(markPlayerActions.MarkIsPlayer, dataflowBlockOptions);
            var secondsSinceLastActionBlock = new TransformBlock<PlayerAction, PlayerAction>(afkmeasurer.Update, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var playerActionConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);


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

            await readLines.SendAsync(true);

            readLines.Complete();

            await playerActionConsumer.Completion;
        }
    }
}
