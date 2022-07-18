using Services;
using System;

namespace App.Pipelines
{
    internal class CompatParser
    {
        public static Func<PlayerAction, PlayerAction> AssignCombatID = (s) => {
            if(s == null)
                Console.WriteLine("null");
            s.CombatId = Guid.NewGuid();
            return s; 
        };
    }
}