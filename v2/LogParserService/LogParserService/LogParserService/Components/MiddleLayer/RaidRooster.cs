using EqParseModels.Models;
using LogParserService.Components.RaidServices;

namespace LogParserService.Components.MiddleLayer
{
    internal class RaidRooster : IPipelineMiddleLayer
    {
        private readonly RoosterService service;

        public RaidRooster()
        {
            //service = new RaidRoosterService();
        }

        public PlayerAction Update(PlayerAction pa)
        {
            return pa;
        }
    }
}
