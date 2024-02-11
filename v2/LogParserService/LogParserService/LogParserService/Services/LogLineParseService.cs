using EqParseModels.Models;
using Google.Protobuf.WellKnownTypes;
using Grpc.Core;
using LogParserService.Components;
using LogParserService.Components.Consumers;
using LogParserService.Components.Producers;
using LogParserService.Components.RaidServices;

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

            ILogSource source = new RpcSource(requestStream);
            RoosterService roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");
            IPlayerActionConsumer consumer = new RpcResponse(responseStream);

            await new PlayerActionPipeline().RunAsPlayerConsumerAsync("Anamorf", source, consumer, 10, roosterService);
        }


        class RpcResponse : IPlayerActionConsumer
        {
            private readonly IServerStreamWriter<ParseReply> responseStream;

            public RpcResponse(IServerStreamWriter<ParseReply> responseStream)
            {
                this.responseStream = responseStream;
            }

            public void ConsumeBatch(IEnumerable<PlayerAction> actions)
            {
                foreach (var action in actions) { 
                    responseStream.WriteAsync(FromPlayerAction(action));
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
        

        class RpcSource : ILogSource
        {
            private readonly IAsyncStreamReader<ParseRequest> stream;

            public RpcSource(IAsyncStreamReader<ParseRequest> requestStream)
            {
                this.stream = requestStream;
            }

            public async IAsyncEnumerable<string> Read(bool ignore)
            {
                while (await stream.MoveNext())
                {
                    var logline = stream.Current.Logline;
                    yield return logline;
                }
            }
        }
    }
}
