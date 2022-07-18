
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines
{
    internal class FileTailer
    {
        public static Func<string, IEnumerable<string>> Read = (s) =>
        {
            return File.ReadLines(s);
        };
    }
}

