using ParseService.Model;
using ParseService.Services.RaidServices;
using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.MiddleLayer
{
    public class MarkPlayerActions
    {
        private readonly RoosterService roosterService;

        public MarkPlayerActions(RoosterService roosterService)
        {
            this.roosterService = roosterService;
        }

        public PlayerAction MarkIsPlayer(PlayerAction pa)
        {
            if (pa.ActingActor != null && roosterService.IsPlayer(pa.ActingActor))
                pa.ActingActorIsPlayer = true;
            if (pa.TargetActor != null && roosterService.IsPlayer(pa.TargetActor))
                pa.TargetActorIsPlayer = true;

            return pa;
        }
    }
}
