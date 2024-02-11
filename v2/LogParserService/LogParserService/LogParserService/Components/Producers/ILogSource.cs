using System.Collections.Generic;

namespace LogParserService.Components.Producers
{
    public interface ILogSource
    {
        public IAsyncEnumerable<string> Read(bool ignore);
    }
}