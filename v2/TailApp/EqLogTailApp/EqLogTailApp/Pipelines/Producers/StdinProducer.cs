using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class StdinProducer : TextReaderSource
    {
        public StdinProducer() : base(Console.In)
        {
        }
    }
}
