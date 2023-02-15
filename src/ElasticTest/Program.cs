using Elastic.Clients.Elasticsearch;
using Elastic.Transport;
using Services;
using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;
using System.Linq;

namespace ElasticTest
{
    internal class Program
    {
        static async Task Main(string[] args)
        {
            Console.WriteLine("Hello World!");

            //var client = new ElasticsearchClient("elastic", new ApiKey("changeme"));
            //var settings = new ElasticsearchClientSettings(new Uri(@"http://localhost:9200"));
            var settings = new ElasticsearchClientSettings()
                .DefaultMappingFor<PlayerAction>(i => i
                    .IndexName("playeractions")
                    .IdProperty(p => p.CombatId)
                    
                )
                //.EnableDebugMode()
                //.PrettyJson()
                .RequestTimeout(TimeSpan.FromMinutes(2));

            var client = new ElasticsearchClient(settings);
            var ticks = DateTime.Now.AddHours(-2).Ticks;

            var rand = new Random();

            for (int i = 0; i < 3600; i++)
            {
                var player = new PlayerAction(ParseMatchTypes.Hit);
                player.Extra = "(Critical)";
                player.Amount = rand.Next(2000);
                player.EventOccuredAt = new DateTime(ticks).AddSeconds(i);
                player.ActionSequence = i;
                player.ActingActor = "Anamorf";
                player.TargetActor = "Big Boss";
                player.Action = "hit";
                player.Skill = "flying kick";
                player.Type = "damage";
                player.CombatId = Guid.NewGuid();


                var response = await client.IndexAsync(player, request => request.Index("playeractions"));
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

