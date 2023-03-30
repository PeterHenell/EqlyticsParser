using Elastic.Clients.Elasticsearch;
using Elastic.Transport;
using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;
using System.Linq;
using ParseService.Model;

namespace App.Pipelines.Consumers
{
    internal class ElasticsearchConsumer : IPlayerActionConsumer
    {
        private const string IndexName = "playeractions";
        readonly ElasticsearchClient client;
        public ElasticsearchConsumer()
        {
            var settings = new ElasticsearchClientSettings(new Uri("http://elastic:changeme@localhost:9200"))
                .DefaultMappingFor<PlayerAction>(i => i
                    .IndexName(IndexName)
                    .IdProperty(p => p.ActionId)
                )
                .RequestTimeout(TimeSpan.FromMinutes(2));

            client = new ElasticsearchClient(settings);
            //truncate
            client.DeleteByQuery<PlayerAction>(IndexName, dbqr => dbqr.Query(q => q.QueryString(qs => qs.Query("*"))));
        }

        public async void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            var response = await client.IndexManyAsync(lines);
            if (!response.IsValidResponse)
            {
                Console.WriteLine(response.ElasticsearchServerError);
                foreach (var w in response.ElasticsearchWarnings)
                    Console.Error.WriteLine(w.ToString());
            }
        }
    }
}
