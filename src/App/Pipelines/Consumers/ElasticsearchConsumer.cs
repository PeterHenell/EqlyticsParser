using Elastic.Clients.Elasticsearch;
using Elastic.Transport;
using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;
using System.Linq;
using ParseService.Model;
using System.Reflection.Metadata;
using App.Pipelines.Transformers;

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
                .RequestTimeout(TimeSpan.FromSeconds(2));

            client = new ElasticsearchClient(settings);
            //var response = client.Indices.DeleteAsync(IndexName);

            client.Indices.Create<PlayerAction>(i =>
                i.Mappings(
                    m => m.Properties(p => p
                    .Keyword(s => s.ParseMatchType)
                    .Keyword(s => s.ActingActor)
                    .Keyword(s => s.TargetActor)
                    .Keyword(s => s.Skill)
                    .Keyword(s => s.Action)
                    .Keyword(s => s.Extra)
                    .Keyword(s => s.Type)
                    .Keyword(s => s.What)
                    .Keyword(s => s.CombatId)
                    .Keyword(s => s.ActionSequence) 
                    .Keyword(s => s.ActingActorIsPlayer)
                    .Keyword(s => s.TargetActorIsPlayer)
                    .Date(s => s.EventOccuredAt)
            )));

            ////truncate
            //client.DeleteByQuery<PlayerAction>(IndexName, dbqr => dbqr.Query(q => q.QueryString(qs => qs.Query("*"))));
        }

        public async void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            var response = await client.IndexManyAsync(lines);
            if (!response.IsValidResponse)
            {
                Console.WriteLine(response.ElasticsearchServerError);
                foreach (var w in response.ElasticsearchWarnings)
                    Console.Error.WriteLine(w.ToString());
                foreach (var w in response.ItemsWithErrors)
                    Console.Error.WriteLine(w.Error.Reason);
            }
        }
    }
}

