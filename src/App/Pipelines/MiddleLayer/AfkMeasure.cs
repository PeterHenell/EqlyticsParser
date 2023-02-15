using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Threading.Tasks;

namespace App.Pipelines.MiddleLayer
{
    internal class AFKMeasure : IPipelineMiddleLayer
    {
        private readonly Dictionary<string, DateTime> PlayerLastActionMap = new();

        internal PlayerAction Update(PlayerAction pa)
        {

            //if (PlayerLastActionMap.ContainsKey(pa.ActingActor))
            //{
            //    //PlayerLastActionMap[pa.ActingActor] = pa.EventOccuredAt;
            //    //pa.SecondsSinceLastAction = (int)(pa.EventOccuredAt - PlayerLastActionMap[pa.ActingActor]).TotalSeconds;
            //}
            //else
            //{
            //    //PlayerLastActionMap.Add(pa.ActingActor, pa.EventOccuredAt);
            //    //pa.SecondsSinceLastAction = 0;
            //}

            return pa;
        }

        public void Publish(IAFKConsumer consumer, DateTime logtime)
        {
            //string key = "";
            //var value = 10;
            //consumer.Publish(key, value);
        }
    }
}