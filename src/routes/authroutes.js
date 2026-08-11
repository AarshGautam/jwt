const express = require("express");

const {
  signup,
  login,
  logout,
} = require("../controllers/authController");

const protect = require("../middleware/authMiddleware");
const User = require("../models/User");

const router = express.Router();

router.post("/signup", signup);
router.post("/login", login);
router.post("/logout", logout);

router.get("/me", protect, async (req, res) => {
  res.json({
    user: req.user,
  });
});

module.exports = router;