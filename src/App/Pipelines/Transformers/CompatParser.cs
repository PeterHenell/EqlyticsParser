using ParseService.Model;
using System;

namespace App.Pipelines.Transformers
{
    internal class CompatParser
    {
        public static Func<PlayerAction, PlayerAction> AssignCombatID = (s) =>
        {
            if (s == null)
                Console.WriteLine("null");
            s.CombatId = Guid.NewGuid();
            return s;
        };
    }
}