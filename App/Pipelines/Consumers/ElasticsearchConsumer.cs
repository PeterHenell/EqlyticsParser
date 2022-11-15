using Elastic.Clients.Elasticsearch;
using Elastic.Transport;
using Services;
using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;

namespace App.Pipelines.Consumers
{
    internal class ElasticsearchConsumer : IPlayerActionConsumer
    {
        readonly ElasticsearchClient client;
        public ElasticsearchConsumer()
        {
            var settings = new ElasticsearchClientSettings()
                .DefaultMappingFor<PlayerAction>(i => i
                    .IndexName("playeractions")
                    .IdProperty(p => p.CombatId)

                )
                //.EnableDebugMode()
                //.PrettyJson()
                .RequestTimeout(TimeSpan.FromMinutes(2));

            client = new ElasticsearchClient(settings);
            client.Indices.Delete("playeractions");
        }

        public async void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            foreach (var item in lines)
            {
                if (item.ParseMatchType != ParseMatchTypes.ParseFailed)
                {
                    var response = await client.IndexAsync(item, request => request.Index("playeractions"));
                    if (!response.IsValidResponse)
                    {
                        Console.WriteLine(response.ElasticsearchServerError);
                        foreach (var w in response.ElasticsearchWarnings)
                            Console.WriteLine(w.ToString());
                    }
                }
            }
            
            
        }
    }
}
