using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class EqLogSource : TextReaderSource, ILogSource
    {
        //private string sourcePath;

        public EqLogSource(string sourcePath) 
            : base(File.OpenText(sourcePath))
        {
            //this.sourcePath = sourcePath;
            //File.OpenText(sourcePath)
        }

        //public IEnumerable<string> Read(bool ignore)
        //{
        //    return File.ReadLines(sourcePath);
        //}
    }
}
