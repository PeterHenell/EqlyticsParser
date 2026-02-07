using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Text;
using System.Linq;
using App.Pipelines.Transformers;

namespace App.Pipelines.Consumers
{
    internal class StdOutConsumer : IPlayerActionConsumer
    {
        public event Action<int>? OnBatchConsumed;

        public void ConsumeBatch(IEnumerable<PlayerAction> actions)
        {
            int count = 0;
            foreach (var pa in actions)
            {
                if (pa == null)
                {
                    throw new InvalidOperationException("pa is null in consumer");
                }
                var content = JsonTransformer.Transform(pa);

                Console.Out.Write(content);
                Console.Out.Write("\n");
                Console.WriteLine(content);
                count++;
            }
            
            OnBatchConsumed?.Invoke(count);
        }
    }
}
