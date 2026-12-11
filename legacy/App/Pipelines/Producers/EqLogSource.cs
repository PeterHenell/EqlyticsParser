using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    public class EqLogSource : TextReaderSource, ILogSource
    {
        public EqLogSource(string sourcePath) 
            : base(File.OpenText(sourcePath))
        {
        }
    }
}
