using System;
using System.IO;
using System.Linq;

namespace App.Pipelines
{
    internal class FileConsumer
    {
        static int i = 0;

        public static Action<string[]> Consume = (s) => {
            
            using (var writer = new StreamWriter(@"c:\temp\output\test.json", true))
                foreach (var a in s)
                {
                    if (a != null)
                    {
                        writer.WriteLine(a);
                    }
                }
        };
    }
}