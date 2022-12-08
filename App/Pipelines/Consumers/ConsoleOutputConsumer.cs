using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Text;
using System.Linq;
using App.Pipelines.Transformers;

namespace App.Pipelines.Consumers
{
    internal class ConsoleOutputConsumer : IPlayerActionConsumer
    {
        public void ConsumeBatch(IEnumerable<PlayerAction> actions)
        {
            foreach (var pa in actions)
            {
                if (pa != null)
                {
                    var content = JsonTransformer.Transform(pa);

                    Console.Out.Write(content);
                    Console.Out.Write("\n");
                }
            }
        }
    }
}
