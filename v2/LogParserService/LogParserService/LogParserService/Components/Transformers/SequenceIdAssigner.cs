using EqParseModels.Models;
using System;
using System.Threading;

namespace LogParserService.Components.Transformers
{
    internal class SequenceIdAssigner
    {
        static long i = 0;
        public static Func<PlayerAction, PlayerAction> Assign = (pa) =>
        {
            pa.ActionSequence = DateTime.UtcNow.Ticks; //Interlocked.Increment(ref i);
            return pa;
        };
    }
}