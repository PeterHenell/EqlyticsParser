using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.CompilerServices;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class StdinProducer : TextReaderSource, ILogSource
    {
        
        public StdinProducer() : base(Console.In)
        {
        }
    }
}
