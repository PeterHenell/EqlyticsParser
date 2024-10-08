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
        public static void RunAsPlayerConsumer(string playerName, ILogSource source, IPlayerActionConsumer consumer, int batchSize, RoosterService roosterService)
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
            //var updateRaidRoosterBlock = new TransformBlock<PlayerAction, PlayerAction>(RaidRooster.Update, dataflowBlockOptions);
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(SequenceIdAssigner.Assign, dataflowBlockOptions);
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(CompatParser.AssignCombatID, dataflowBlockOptions);
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var playerActionConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);

            // lägg till en transformer som har en tråd som triggar varje sekund som rapporterar till annat index. 
            // när events kommer kan transformern uppdatera saker i <state> som sedan blir publiserat varje sekund
            // tex hålla state på allas senaste action, och var 15e sekund skicka hela det till elasticsearch
            // transformern skall returnera pa direkt, inte vänta på sin bakomliggande tråd

            // detta kan användas för raid attendance också
            // då kan raid attendance uppdateras varje gång någon joinar eller lämnar raidet, dvs uppdatera hela state, eller en gång var 30e minut


            readLines.LinkTo(actionParserBlock, linkOptions);
            // filter only to include succeded parses
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            // failed parses get sunk into /dev/nul
            //var errorBlock = new TransformBlock<PlayerAction, PlayerAction>(x => { Console.Error.WriteLine(JsonTransformer.Transform(x)); return x; }); ;
            //actionParserBlock.LinkTo(errorBlock, linkOptions);
            //errorBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            actionParserBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            fixActorsBlock.LinkTo(markActorsBlock, linkOptions);
            markActorsBlock.LinkTo(secondsSinceLastActionBlock, linkOptions);
            secondsSinceLastActionBlock.LinkTo(assignCombatId, linkOptions);
            assignCombatId.LinkTo(assignSequenceID, linkOptions);
            assignSequenceID.LinkTo(batchActions, linkOptions);
            
            batchActions.LinkTo(playerActionConsumer, linkOptions);

            readLines.Post(true);

            while (!source.Complete)
                Thread.Sleep(100);
            
            readLines.Complete();

            playerActionConsumer.Completion.Wait();
        }
    }
}
