using EqParseModels.Models;
using Google.Protobuf.WellKnownTypes;
using Grpc.Core;
using LogParserService.Components;
using LogParserService.Components.Consumers;
using LogParserService.Components.Producers;
using LogParserService.Components.RaidServices;
using System.Threading;
using System;
using System.IO;
using static System.Collections.Specialized.BitVector32;

namespace LogParserService.Services
{
    public class LogLineParseService : EqLogParseService.EqLogParseServiceBase
    {
        private readonly ILogger<LogLineParseService> _logger;
        public LogLineParseService(ILogger<LogLineParseService> logger)
        {
            _logger = logger;
        }

        public async override Task ParseLine(IAsyncStreamReader<ParseRequest> requestStream, IServerStreamWriter<ParseReply> responseStream, ServerCallContext context)
        {
            _logger.LogInformation("hi");

            var roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");
            var pipeline = new LogParserPipeline("Anamorf", roosterService);

            var lines = new List<string>();
            int c = 0;
            while (await requestStream.MoveNext())
            {
                c++;
                var logline = requestStream.Current.Logline;
                lines.Add(logline);

                if (c > 1000)
                {
                    foreach (var action in pipeline.ProcessMany(lines))
                    {
                        if (action != null)
                            await responseStream.WriteAsync(FromPlayerAction(action));
                    }

                    lines = new List<string>();
                    c = 0;
                }
            }
            foreach (var action in pipeline.ProcessMany(lines))
            {
                if (action != null)
                    await responseStream.WriteAsync(FromPlayerAction(action));
            }

        }

        private ParseReply FromPlayerAction(PlayerAction action)
        {
            return new ParseReply
            {
                ActingActor = action.ActingActor,
                ActingActorIsPlayer = action.ActingActorIsPlayer,
                Action = action.Action,
                ActionId = action.ActionId.ToString(),
                ActionSequence = action.ActionSequence,
                Amount = action.Amount,
                CombatId = action.CombatId.ToString(),
                EventOccuredAt = Timestamp.FromDateTime(action.EventOccuredAt),
                Extra = action.Extra,
                Skill = action.Skill,
                TargetActor = action.TargetActor,
                TargetActorIsPlayer = action.TargetActorIsPlayer,
                Type = action.Type,
                UnrealizedAmount = action.UnrealizedAmount,
                What = action.What,
                ParseMatchType = action.ParseMatchType.ToString()
            };
        }
    }


}
