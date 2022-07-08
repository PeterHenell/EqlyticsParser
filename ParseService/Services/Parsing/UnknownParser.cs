using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class UnknownParser : LogParser
    {
        public override bool CanParse(string line)
        {
            return true;
        }

        public override PlayerAction Parse(string line)
        {
            //System.Console.WriteLine(line);
            return PlayerAction.Unknown;
        }
    }
}
