using ParseService.Model;
using System;
using System.Threading;

namespace App.Pipelines.Transformers
{
    internal class SequenceIdAssigner
    {
        static int i = 0;
        public static Func<PlayerAction, PlayerAction> Assign = (s) =>
        {
            if (s == null)
            {
                Console.WriteLine(s);
            }
            s.ActionSequence = Interlocked.Increment(ref i);
            return s;
        };
    }
}