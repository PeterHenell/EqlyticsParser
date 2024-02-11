using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Text;

namespace LogParserService.Components.Transformers
{
    internal class FixActors
    {
        public FixActors(string playerName)
        {
            PlayerName = playerName;
        }

        public string PlayerName { get; }

        public PlayerAction FixActorAndTarget(PlayerAction pa)
        {
            if (pa.ActingActor is not null)
            {
                if (pa.ActingActor.ToUpper() == "YOU")
                    pa.ActingActor = PlayerName;
                if (pa.ActingActor.ToLower() == "your")
                    pa.ActingActor = PlayerName;
            }

            if (pa.TargetActor is not null)
            {
                if (pa.TargetActor.ToUpper() == "YOU")
                    pa.TargetActor = PlayerName;
                if (pa.TargetActor.ToLower() == "himself" || pa.TargetActor.ToLower() == "herself" || pa.TargetActor.ToLower() == "itself")
                    pa.TargetActor = pa.ActingActor;
            }
            if (pa.Action == "frenzy" || pa.Action == "frenzies")
            {
                pa.TargetActor = pa.TargetActor.Replace("on ", "");
            }
            if (pa.Extra is not null)
                pa.Extra = pa.Extra.Trim();
            return pa;
        }
    }
}
