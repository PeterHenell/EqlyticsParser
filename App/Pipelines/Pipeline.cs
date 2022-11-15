using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Threading.Tasks.Dataflow;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using Services;
using Services.Parsing;

namespace App.Pipelines
{
    internal class Pipeline
    {
        //public async Task RunAsync(string playerName, ILogSource source,  IPlayerActionConsumer consumer, int batchSize)
        //{
        //    ///*
        //    //    read line from log TransformManyBlock
        //    //    assign sequenceid TransformBlock
        //    //    broadcast to parsers and parse TransformBlock
        //    //    join and fix target and actor
        //    //    assign combat TransformBlock
        //    //    send to consumer ActionBlock

        //    // */

        //    var actorFixer = new FixActors(playerName);

        //    var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
        //    var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 4, BoundedCapacity = DataflowBlockOptions.Unbounded };

        //    var readLines = new TransformManyBlock<bool, string>(source.Read, dataflowBlockOptions);
        //    var actionParserBlock = new TransformBlock<string, PlayerAction>(ActionParser.Parse, dataflowBlockOptions);
        //    var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(actorFixer.FixActorAndTarget, dataflowBlockOptions);
        //    var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
        //    var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
        //    var jsonTransform = new TransformBlock<PlayerAction, string>(JsonTransformer.Transform, dataflowBlockOptions);
        //    var batchActions = new BatchBlock<string>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded});
        //    var fileConsumer = new ActionBlock<string[]>(consumer.ConsumeBatch, dataflowBlockOptions);



        //    readLines.LinkTo(actionParserBlock, linkOptions);
        //    actionParserBlock.LinkTo(fixActorsBlock, linkOptions);
        //    fixActorsBlock.LinkTo(assignCombatId, linkOptions);
            
        //    assignCombatId.LinkTo(assignSequenceID, linkOptions);
        //    assignSequenceID.LinkTo(jsonTransform, linkOptions);
        //    jsonTransform.LinkTo(batchActions, linkOptions);
        //    batchActions.LinkTo(fileConsumer, linkOptions);

        //    await readLines.SendAsync(true);
            
        //    readLines.Complete();

        //    await fileConsumer.Completion;
        //}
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

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 4, BoundedCapacity = DataflowBlockOptions.Unbounded };

            var readLines = new TransformManyBlock<bool, string>(source.Read, dataflowBlockOptions);
            var actionParserBlock = new TransformBlock<string, PlayerAction>(ActionParser.Parse, dataflowBlockOptions);
            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(actorFixer.FixActorAndTarget, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            //var jsonTransform = new TransformBlock<PlayerAction, string>(JsonTransformer.Transform, dataflowBlockOptions);
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var fileConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);



            readLines.LinkTo(actionParserBlock, linkOptions);
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions);
            fixActorsBlock.LinkTo(assignCombatId, linkOptions);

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
