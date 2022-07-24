using System.Collections.Generic;
using System.Threading.Tasks.Dataflow;
using Services;
using Services.Parsing;

namespace App.Pipelines
{
    internal class Pipeline2
    {
        public void Run()
        {
            ///*
            //    read line from log TransformManyBlock
            //    assign sequenceid TransformBlock
            //    broadcast to parsers and parse TransformBlock
            //    join and fix target and actor
            //    assign combat TransformBlock
            //    send to consumer ActionBlock

            // */

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
           
            var DamageParserBlock = new TransformBlock<string, PlayerAction>(line => new DamageParser().TryParse(line));
            var HealParserBlock = new TransformBlock<string, PlayerAction>(line => new HealParser().TryParse(line));
            var DamageOverTimeParserBlock = new TransformBlock<string, PlayerAction>(line => new DamageOverTimeParser().TryParse(line));
            var DamageOverTimeNoActorParserBlock = new TransformBlock<string, PlayerAction>(line => new DamageOverTimeNoActorParser().TryParse(line));
            var DamageShieldParserBlock = new TransformBlock<string, PlayerAction>(line => new DamageShieldParser().TryParse(line));
            var MissParserBlock = new TransformBlock<string, PlayerAction>(line => new MissParser().TryParse(line));
            var LootParserBlock = new TransformBlock<string, PlayerAction>(line => new LootParser().TryParse(line));
            var SlainParserBlock = new TransformBlock<string, PlayerAction>(line => new SlainParser().TryParse(line));
            var ResistedParserBlock = new TransformBlock<string, PlayerAction>(line => new ResistedParser().TryParse(line));
            var BeginCastingParserBlock = new TransformBlock<string, PlayerAction>(line => new BeginCastingParser().TryParse(line));
            var InteruptedParserBlock = new TransformBlock<string, PlayerAction>(line => new InteruptedParser().TryParse(line));
            var AffectedBySpellParserBlock = new TransformBlock<string, PlayerAction>(line => new AffectedBySpellParser().TryParse(line));
            var ActivateDiscParserBlock = new TransformBlock<string, PlayerAction>(line => new ActivateDiscParser().TryParse(line));
            
            //var actionParser = new ActionParser("Anamorf");
            //var parseBlock = new TransformBlock<string, PlayerAction>(s => actionParser.Parse(s));


            var failedParse = new TransformBlock<PlayerAction, PlayerAction>(pa => { if (pa == null) return PlayerAction.Unknown; else return pa; });
            var readLines = new TransformManyBlock<string, string>(FileTailer.Read);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID);
            var jsonTransform = new TransformBlock<PlayerAction, string>(JsonTransformer.Transform);
            var batchActions = new BatchBlock<string>(1000);
            var fileConsumer = new ActionBlock<string[]>(FileConsumer.Consume);
            var broadcaster = new BroadcastBlock<string>(null);

            // create pipeline
            //readLines.LinkTo(broadcaster, linkOptions);
            //foreach (var parser in parsers)
            //{
            //    broadcaster.LinkTo(parser, linkOptions);
            //    parser.LinkTo(failedParse, linkOptions);
            //}

            //readLines.LinkTo(parseBlock, linkOptions);
            //parseBlock.LinkTo(assignCombatId, linkOptions);

            //failedParse.LinkTo(assignCombatId, linkOptions);
            assignCombatId.LinkTo(assignSequenceID, linkOptions);
            assignSequenceID.LinkTo(jsonTransform, linkOptions);
            jsonTransform.LinkTo(batchActions, linkOptions);
            batchActions.LinkTo(fileConsumer, linkOptions);

            //batchActions.Completion.ContinueWith(delegate { fileConsumer.Complete(); });

            readLines.Post(@"C:\Games\eqlogs backups\eqlog_Anamorf_aradune.txt");
            readLines.Complete();

            fileConsumer.Completion.Wait();

            

        }
    }
}
