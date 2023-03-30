using ParseService.Model;
using System;

namespace App.Pipelines.Transformers
{
    internal class CompatParser
    {
        public static Func<PlayerAction, PlayerAction> AssignCombatID = (pa) =>
        {
            pa.CombatId = Guid.NewGuid();
            return pa;
        };
    }
}