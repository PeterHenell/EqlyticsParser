using ParseService.Model;
using ParseService.Services.RaidServices;
using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.MiddleLayer
{
    internal class RaidRooster : IPipelineMiddleLayer
    {
        private readonly RaidRoosterService service;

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
