using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Threading.Tasks.Dataflow;
using App.Pipelines.Consumers;
using App.Pipelines.MiddleLayer;
using App.Pipelines.Producers;
using App.Pipelines.Transformers;
using ParseService.Model;
using Services.Parsing;

namespace App.Pipelines
{
    internal class PlayerActionPipeline
    {
        public async Task RunAsPlayerConsumerAsync(string playerName, ILogSource source, IPlayerActionConsumer consumer, int batchSize)
        {
            ///*
            //    read line from log TransformManyBlock
            //    assign sequenceid TransformBlock
            //    broadcast to parsers and parse TransformBlock
            //    join and fix target and actor
            //    assign combat TransformBlock
            //    send to consumer ActionBlock

            // */

            var actorFixer = new FixActors(playerName);
            var afkmeasurer = new AFKMeasure();
            var markPlayerActions = new MarkPlayerActions(null);

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 4, BoundedCapacity = DataflowBlockOptions.Unbounded };

            var readLines = new TransformManyBlock<bool, string>(source.Read, dataflowBlockOptions);
            var actionParserBlock = new TransformBlock<string, PlayerAction>(ActionParser.Parse, dataflowBlockOptions);
            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(actorFixer.FixActorAndTarget, dataflowBlockOptions);
            var markActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(markPlayerActions.MarkIsPlayer, dataflowBlockOptions);
            var secondsSinceLastActionBlock = new TransformBlock<PlayerAction, PlayerAction>(afkmeasurer.Update, dataflowBlockOptions);
            //var updateRaidRoosterBlock = new TransformBlock<PlayerAction, PlayerAction>(RaidRooster.Update, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var fileConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);

            // lägg till en transformer som har en tråd som triggar varje sekund som rapporterar till annat index. 
            // när events kommer kan transformern uppdatera saker i <state> som sedan blir publiserat varje sekund
            // tex hålla state på allas senaste action, och var 15e sekund skicka hela det till elasticsearch
            // transformern skall returnera pa direkt, inte vänta på sin bakomliggande tråd

            // detta kan användas för raid attendance också
            // då kan raid attendance uppdateras varje gång någon joinar eller lämnar raidet, dvs uppdatera hela state, eller en gång var 30e minut


            readLines.LinkTo(actionParserBlock, linkOptions);
            // filter only to include succeded parses
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions, p => p == null || p.ParseMatchType != ParseMatchTypes.ParseFailed);
            // failed parses get sunk into /dev/nul
            actionParserBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            fixActorsBlock.LinkTo(markActorsBlock, linkOptions);
            markActorsBlock.LinkTo(secondsSinceLastActionBlock, linkOptions);
            secondsSinceLastActionBlock.LinkTo(assignCombatId, linkOptions);
            assignCombatId.LinkTo(assignSequenceID, linkOptions);
            assignSequenceID.LinkTo(batchActions, linkOptions);
            //jsonTransform.LinkTo(batchActions, linkOptions);
            batchActions.LinkTo(fileConsumer, linkOptions);

            await readLines.SendAsync(true);

            readLines.Complete();

            await fileConsumer.Completion;
        }
    }
}
