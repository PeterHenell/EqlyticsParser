using System;
using System.Collections.Generic;
using System.IO;

namespace Model
{
    public class RaidRooster
    {
        public DateTime TakenAt { get; set; }
        public string RaidRoosterFile { get; set; }
        public List<Player> AttendingMembers { get; set; }

        public RaidRooster()
        {
            AttendingMembers = new List<Player>();
        }
    }
}