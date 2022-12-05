using System.Collections.Generic;

namespace App.Pipelines.Producers
{
    public interface ILogSource
    {
        public IEnumerable<string> Read(bool ignore);
    }
}