using Google.Cloud.BigQuery.V2;
using System;
using System.Collections.Generic;
using System.Text;

namespace App
{
    internal class BigQuerySteamConsumer
    {
        public void Consume(IEnumerable<Services.PlayerAction> actions)
        {
            //List<BigQueryInsertRow> _list = new List<BigQueryInsertRow>();
            //foreach(var action in actions)
            //{
            //    BigQueryInsertRow bigQueryInsertRow = new BigQueryInsertRow();
             
            //    bigQueryInsertRow.Add(new Dictionary<string, object>{
            //        { "ActingActor", action.ActingActor },
            //        { "ActingActor", action.Amount },
            //        { "ActingActor", action.Action },
            //        { "ActingActor", action.Type },
            //        { "ActingActor", action.ActionSequence},
            //        { "ActingActor", action.CombatId },
            //        { "ActingActor", action.EventOccuredAt },
            //        { "ActingActor", action.Extra },
            //        { "ActingActor", action.ParseMatchType },
            //        { "ActingActor", action.Skill },
            //        { "ActingActor", action.TargetActor },
            //        { "ActingActor", action.UnrealizedAmount },
            //        { "ActingActor", action.What }
            //    });
            //}

            //BigQueryClient client;
            //client.InsertRows(datasetId, tableId, _rows);
        }

    }
}
