using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class EqLogSource : ILogSource
    {
        private string sourcePath;

        public EqLogSource(string sourcePath)
        {
            this.sourcePath = sourcePath;
        }

        public IEnumerable<string> Read(bool ignore)
        {
            return File.ReadLines(sourcePath);
        }
    }
}
