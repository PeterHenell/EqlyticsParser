using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.Consumers
{
    interface IPlayerActionConsumer
    {
        public void ConsumeBatch(IEnumerable<string> lines);
    }
}
