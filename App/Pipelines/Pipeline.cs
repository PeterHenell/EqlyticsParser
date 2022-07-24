using System.Collections.Generic;
using System.IO;
using System.Threading.Tasks;
using System.Threading.Tasks.Dataflow;
using Services;
using Services.Parsing;

namespace App.Pipelines
{
    internal class Pipeline
    {
        public async Task RunAsync(FullOptions opts)
        {
            ///*
            //    read line from log TransformManyBlock
            //    assign sequenceid TransformBlock
            //    broadcast to parsers and parse TransformBlock
            //    join and fix target and actor
            //    assign combat TransformBlock
            //    send to consumer ActionBlock

            // */
            if (File.Exists(@"c:\temp\output\test.json"))
            {
                File.Delete(@"c:\temp\output\test.json");
            }
            

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            //var linkOptions = new DataflowLinkOptions { };
            ExecutionDataflowBlockOptions dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 10, BoundedCapacity = DataflowBlockOptions.Unbounded };
            //var parsers = new List<TransformBlock<string, PlayerAction>>
            //{
            //    new TransformBlock<string, PlayerAction>(line => new DamageParser().TryParse(line), dataflowBlockOptions),
            //    //new TransformBlock<string, PlayerAction>(line => new HealParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new DamageOverTimeParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new DamageOverTimeNoActorParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new DamageShieldParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new MissParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new LootParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new SlainParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new ResistedParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new BeginCastingParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new InteruptedParser().TryParse(line)),
            //    //new TransformBlock<string, PlayerAction>(line => new AffectedBySpellParser().TryParse(line)),
            //    new TransformBlock<string, PlayerAction>(line => new ActivateDiscParser().TryParse(line), dataflowBlockOptions)
            //};
            //new ExecutionDataflowBlockOptions
            //{
            //    MaxDegreeOfParallelism = DataflowBlockOptions.Unbounded,
            //});

            var actionParserBlock = new TransformBlock<string, PlayerAction>(input => new ActionParser(opts.PlayerName).Parse(input));


            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(pa => new FixActors(opts.PlayerName).FixActorAndTarget(pa), dataflowBlockOptions);
            //var failedParse = new TransformBlock<PlayerAction, PlayerAction>(pa => { if (pa == null) return PlayerAction.Unknown; else return pa; }, dataflowBlockOptions);

            var readLines = new TransformManyBlock<string, string>(FileTailer.Read, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            var jsonTransform = new TransformBlock<PlayerAction, string>(JsonTransformer.Transform, dataflowBlockOptions);
            var batchActions = new BatchBlock<string>(1000);
            var fileConsumer = new ActionBlock<string[]>(FileConsumer.Consume, new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 1 });
            //var broadcaster = new BroadcastBlock<string>(null, dataflowBlockOptions);



            // create pipeline
            //readLines.LinkTo(broadcaster, linkOptions);
            //foreach (var parser in parsers)
            //{
            //    broadcaster.LinkTo(parser, linkOptions);
            //    parser.LinkTo(failedParse, linkOptions);
            //}

            readLines.LinkTo(actionParserBlock, linkOptions);
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions);
            //failedParse.LinkTo(fixActorsBlock, linkOptions);
            fixActorsBlock.LinkTo(assignCombatId, linkOptions);
            
            assignCombatId.LinkTo(assignSequenceID, linkOptions);
            assignSequenceID.LinkTo(jsonTransform, linkOptions);
            jsonTransform.LinkTo(batchActions, linkOptions);
            batchActions.LinkTo(fileConsumer, linkOptions);

            //broadcaster.Completion.ContinueWith(delegate { fileConsumer.Complete(); });

            //foreach (var line in File.ReadLines(@"C:\Games\eqlogs backups\eqlog_Anamorf_aradune.txt"))
            //{
            //    broadcaster.Post(line);
            //}
            await readLines.SendAsync(@"C:\Games\eqlogs backups\eqlog_Anamorf_aradune.txt");
            //readLines.Complete();
            
            readLines.Complete();

            await fileConsumer.Completion;
        }

        //public async Task<ParserBase> GetParser(string input)
        //{

        //}
    }
}
