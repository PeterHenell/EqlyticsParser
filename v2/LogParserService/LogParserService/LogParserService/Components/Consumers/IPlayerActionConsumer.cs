using EqParseModels.Models;

namespace LogParserService.Components.Consumers
{
    public interface IPlayerActionConsumer
    {
        public void ConsumeBatch(IEnumerable<PlayerAction> actions);
    }
}
