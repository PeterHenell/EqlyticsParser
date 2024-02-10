using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.Consumers
{
    public interface IPlayerActionConsumer
    {
        public void ConsumeBatch(IEnumerable<PlayerAction> actions);
    }
}
