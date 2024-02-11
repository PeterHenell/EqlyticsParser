using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class CombatParser
    {
        //class Combat
        //{
        //    public string TargetActor;
        //    public DateTime eventTime;
        //    public Guid CombatId;
        //}
        //private readonly Dictionary<string, Combat> combats;
        //private int compatTimeoutSeconds;

        //public CombatParser(int combatTimeoutSeconds)
        //{
        //    combats = new Dictionary<string, Combat>();
        //    compatTimeoutSeconds = combatTimeoutSeconds;
        //}

        //public PlayerAction Action(PlayerAction pa)
        //{
        //    if (pa.ParseMatchType == ParseMatchTypes.ParseFailed)
        //        return pa;
        //    if (pa.TargetActor == null)
        //        return pa;

        //    if (!combats.ContainsKey(pa.TargetActor))
        //    {
        //        NewCombat(pa);
        //    }
        //    else
        //    {
        //        if (pa.EventOccuredAt - combats[pa.TargetActor].eventTime >= TimeSpan.FromSeconds(compatTimeoutSeconds))
        //        {
        //            combats.Remove(pa.TargetActor);
        //            NewCombat(pa);
        //        }

        //        combats[pa.TargetActor].eventTime = pa.EventOccuredAt;
        //    }
        //    pa.CombatId = combats[pa.TargetActor].CombatId;
        //    return pa;
        //}
        //private void NewCombat(PlayerAction pa)
        //{
        //    Combat c = new Combat { TargetActor = pa.TargetActor, CombatId = Guid.NewGuid(), eventTime = pa.EventOccuredAt };

        //    combats.Add(pa.TargetActor, c);
        //}
    }
}