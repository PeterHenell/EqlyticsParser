using App.Pipelines.Consumers;
using ElasticService;
using Grpc.Core;

namespace ElasticWriterService.Services
{
    public class ElasticWriterAPI : ElasticService.ElasticService.ElasticServiceBase
    {

        private readonly ILogger<ElasticWriterAPI> _logger;
        public ElasticWriterAPI(ILogger<ElasticWriterAPI> logger)
        {
            _logger = logger;
        }

        public async override Task<ElasticWriteLogResponse> WriteLog(IAsyncStreamReader<LogLineRequest> requestStream, ServerCallContext context)
        {
            var elasticClient = new ElasticsearchConsumer();
            while (await requestStream.MoveNext() && !context.CancellationToken.IsCancellationRequested)
            {
                var req = requestStream.Current;
                elasticClient.Consume(req);
            }
            return await Task.FromResult(new ElasticWriteLogResponse());
        }

    }
}
