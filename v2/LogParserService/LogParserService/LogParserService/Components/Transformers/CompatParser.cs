using EqParseModels.Models;
using System;
using System.Collections.Concurrent;
using System.Collections.Generic;

namespace LogParserService.Components.Transformers
{
    internal class CompatParser
    {

        class Combat
        {
            public string TargetActor { get; set; }
            public DateTime StartedAt { get; set; }
            public DateTime LastSeen { get; set; }
            public Guid CombatId { get; set; } = Guid.NewGuid();
        }

        static readonly ConcurrentDictionary<string, Combat> combats = new ConcurrentDictionary<string, Combat>();

        public static Func<PlayerAction, PlayerAction> AssignCombatID = (pa) =>
        {
            // combat börjar när den inte finns i listan
            // combat tas bort i listan när event kommer in som är mer än 15 sekunder äldre än combat som ligger
            // primary key för combat är targetactor, endast för nonplayer targets
            // om samma primary key dyker upp, uppdatera last seen för combat

            if (pa.TargetActor is null)
            {
                return pa;
            }

            var found = false;
            Combat foundcombat = null;

            var old = new List<string>();

            foreach (var k in combats.Keys)
            {
                if (k == pa.TargetActor)
                {
                    combats[k].LastSeen = pa.EventOccuredAt;
                    found = true;
                    foundcombat = combats[k];
                }
                else
                {
                    if (combats[k].LastSeen > pa.EventOccuredAt.AddSeconds(-15))
                        old.Add(k);
                }
            }

            if (!found)
            {
                var newcombat = new Combat { LastSeen = pa.EventOccuredAt, StartedAt = pa.EventOccuredAt, TargetActor = pa.TargetActor };
                combats.TryAdd(pa.TargetActor, newcombat);
                foundcombat = newcombat;
            }


            pa.CombatId = foundcombat.CombatId;
            return pa;
        };
    }
}