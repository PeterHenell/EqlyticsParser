//using Google.Cloud.BigQuery.V2;
//using System;
//using System.Collections.Generic;
//using System.Text;
//using System.Linq;

//namespace App.Pipelines.Consumers
//{
//    public class BigQueryInsertConsumer : IPlayerActionConsumer
//    {
//        private BigQueryClient _client;

//        public BigQueryInsertConsumer()
//        {
//            var builder = new BigQueryClientBuilder();
//            builder.CredentialsPath = @"C:\Users\Mrm\Downloads\eqlogalytics-298deb9992e8.json";
//            builder.ProjectId = "eqlogalytics";
//            builder.DefaultLocation = "europe-west1";

//            _client = builder.Build();
//        }

//        void IPlayerActionConsumer.ConsumeBatch(IEnumerable<string> lines)
//        {
//            //List<BigQueryInsertRow> _list = new List<BigQueryInsertRow>();
//            //foreach (var action in actions)
//            //{
//            //    BigQueryInsertRow bigQueryInsertRow = new BigQueryInsertRow();

//            //    bigQueryInsertRow.Add(new Dictionary<string, object>{
//            //        { "ActingActor", action.ActingActor },
//            //        { "ActingActor", action.Amount },
//            //        { "ActingActor", action.Action },
//            //        { "ActingActor", action.Type },
//            //        { "ActingActor", action.ActionSequence},
//            //        { "ActingActor", action.CombatId },
//            //        { "ActingActor", action.EventOccuredAt },
//            //        { "ActingActor", action.Extra },
//            //        { "ActingActor", action.ParseMatchType },
//            //        { "ActingActor", action.Skill },
//            //        { "ActingActor", action.TargetActor },
//            //        { "ActingActor", action.UnrealizedAmount },
//            //        { "ActingActor", action.What }
//            //    });
//            //}
//            //var json = new JavaScriptSerializer().Serialize(listOfStrings);

//            //// this is an array of datatype byte
//            //var bytes = System.Text.Encoding.UTF8.GetBytes(json);

//            //// your stream
//            //var memStream = new MemoryStream(bytes);
//            var rows = from line in lines 
//                        where line != null
//                        select line;
//            //foreach (var row in rows)
//            //{
//            //    Console.WriteLine(row);
//            //}
//            var job = _client.UploadJson("raw", "eqevents", null, rows, new UploadJsonOptions { Autodetect = true });
//            job.PollUntilCompleted().ThrowOnAnyError();

//            //client.InsertRows(datasetId, tableId, _rows);
//        }
//    }
//}
