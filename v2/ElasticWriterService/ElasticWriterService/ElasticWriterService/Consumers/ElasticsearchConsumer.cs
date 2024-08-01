using Elastic.Clients.Elasticsearch;
using ElasticService;
using ElasticWriterService.Models;

namespace App.Pipelines.Consumers
{
    public class ElasticsearchConsumer
    {
        private const string IndexName = "playeractions";
        readonly ElasticsearchClient client;
        public ElasticsearchConsumer()
        {
            var settings = new ElasticsearchClientSettings(new Uri("http://elastic:changeme@elasticsearch:9200"))
                .DefaultMappingFor<ElasticPlayerActionDTO>(i => i
                    .IndexName(IndexName)
                    .IdProperty(p => p.ActionId)
                    
                )
                .RequestTimeout(TimeSpan.FromSeconds(2));

            client = new ElasticsearchClient(settings);

           // client.Indices.DeleteAsync(IndexName).Wait();

            client.Indices.Create<ElasticPlayerActionDTO>(i =>
                i.Mappings(
                    m => m.Properties(p => p
                    .Keyword(s => s.ParseMatchType)
                    //.UnsignedLongNumber(s => s.Amount)
                    .Keyword(s => s.ActingActor)
                    .Keyword(s => s.TargetActor)
                    .Keyword(s => s.Skill)
                    .Keyword(s => s.Action)
                    .Keyword(s => s.Extra)
                    .Keyword(s => s.Type)
                    .Keyword(s => s.What)
                    .Keyword(s => s.CombatId)
                    //.UnsignedLongNumber(s => s.ActionSequence) 
                    //.Boolean(s => s.ActingActorIsPlayer)
                    //.Boolean(s => s.TargetActorIsPlayer)
                    .Date(s => s.EventOccuredAt)
            )));
        }

        public async void Consume(LogLineRequest line)
        {
            var response = await client.IndexAsync(ElasticPlayerActionDTO.FromLogLineRequest(line));

            if (!response.IsValidResponse)
            {
                Console.WriteLine(response.ElasticsearchServerError);
                foreach (var w in response.ElasticsearchWarnings)
                    Console.Error.WriteLine(w.ToString());
            }
        }
    }

   
}
