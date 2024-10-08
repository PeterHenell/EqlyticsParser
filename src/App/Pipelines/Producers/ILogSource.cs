using System.Collections.Generic;

namespace App.Pipelines.Producers
{
    public interface ILogSource
    {
        bool Complete { get; }

        public IEnumerable<string> Read(bool ignore);
    }
}