using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class EqLogSource : TextReaderSource
    {
        public EqLogSource(string sourcePath) 
            : base(File.OpenText(sourcePath))
        {
        }

    }
}
