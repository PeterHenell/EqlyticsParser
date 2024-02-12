using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using EQLogParseAPI;
using Google.Protobuf.WellKnownTypes;
using Grpc.Core;
using ParseService.Services.RaidServices;

namespace EQLogParseAPI.Services
{
    public class EqLogParseAPI : EqLogParserService.EqLogParserServiceBase
    {
        private readonly ILogger<EqLogParseAPI> _logger;
        public EqLogParseAPI(ILogger<EqLogParseAPI> logger)
        {
            _logger = logger;
        }

        public async override Task<Empty> ParseLine(IAsyncStreamReader<LogRequest> requestStream, ServerCallContext context)
        {
            _logger.LogInformation("hi");

            await requestStream.MoveNext();
            var player = requestStream.Current.Player is not null ? requestStream.Current.Player : throw new ArgumentNullException(nameof(requestStream));

            IPlayerActionConsumer consumer = new ElasticsearchConsumer();
            ILogSource source = new RpcSource(requestStream);
            var roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");
            await new App.Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(player.Name, source, consumer, player.BatchSize, roosterService);
           
            return await Task.FromResult(new Empty());
        }

        class RpcSource : ILogSource
        {
            private IAsyncStreamReader<LogRequest> stream;

            public RpcSource(IAsyncStreamReader<LogRequest> requestStream)
            {
                this.stream = requestStream;
            }

            public async IAsyncEnumerable<string> Read(bool ignore)
            {
                while (await stream.MoveNext())
                {
                    var logline = stream.Current.Logline is not null ? stream.Current.Logline : throw new InvalidOperationException("second message and forward must be LogLine");
                    yield return logline.Line;
                }
            }
        }
    }
}
