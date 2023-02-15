using ParseService.Model;
using ParseService.Services.RaidServices;
using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.MiddleLayer
{
    public class MarkPlayerActions
    {
        private readonly RaidRoosterService roosterService;

        public MarkPlayerActions(RaidRoosterService roosterService)
        {
            this.roosterService = roosterService;
        }

        public PlayerAction MarkIsPlayer(PlayerAction pa)
        {
            pa.ActingActorIsPlayer = false;
            pa.TargetActorIsPlayer = false;
            return pa;
        }
    }
}
