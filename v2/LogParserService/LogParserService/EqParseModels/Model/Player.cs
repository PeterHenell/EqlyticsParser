using System;

namespace EqParseModels.Models
{
    public class Player
    {
        public string Name { get; set; }
        //public int Level { get; set; }
        //public string Class { get; set; }
        //public int Group { get; set; }

        public static Player Parse(string entry)
        {
            var arr = entry.Split('\t');
            var player = new Player
            {
                //Group = int.Parse(arr[0]),
                Name = arr[0],
                //Level = int.Parse(arr[2]),
                //Class = arr[3]
            };
            return player;
        }
    }
}