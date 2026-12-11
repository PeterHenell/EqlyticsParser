using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Threading;

namespace App.Pipelines.Producers
{
    public class TextReaderSource : ILogSource
    {
        private readonly TextReader reader;

        public TextReaderSource(TextReader input)
        {
            this.reader = input ?? throw new ArgumentNullException(nameof(input));
        }

        public IEnumerable<string> Read(CancellationToken cancellationToken)
        {
            while (!cancellationToken.IsCancellationRequested)
            {
                string line = reader.ReadLine();
                if (line == null) 
                    break;

                yield return line;
            }
        }
    }
}
