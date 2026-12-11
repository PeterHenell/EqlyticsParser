using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.Consumers
{
    public interface IPlayerActionConsumer
    {
        public void ConsumeBatch(IEnumerable<PlayerAction> actions);
        
        /// <summary>
        /// Event raised when a batch is consumed, providing the count of actions processed
        /// </summary>
        event Action<int>? OnBatchConsumed;
    }
}
