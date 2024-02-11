using System.Collections.Generic;

namespace App.Pipelines.Producers
{
    public interface ILogSource
    {
        public IAsyncEnumerable<string> Read(bool ignore);
    }
}