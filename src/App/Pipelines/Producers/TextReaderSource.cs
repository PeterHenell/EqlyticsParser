using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Producers
{
    internal class TextReaderSource : ILogSource
    {
        private readonly TextReader reader;
        private bool _complete;

        public TextReaderSource(TextReader input)
        {
            this.reader = input ?? throw new ArgumentNullException(nameof(input));
            _complete = false;
        }

        public bool Complete { get => _complete; }

        public IEnumerable<string> Read(bool ignore)
        {
            while (true)
            {
                string line = reader.ReadLine();
                if (line == null) 
                    break;

                yield return line;
            }
            _complete = true;
        }
    }
}
