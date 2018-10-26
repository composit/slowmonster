CREATE TABLE logins (
    username VARCHAR(100) UNIQUE NOT NULL PRIMARY KEY,
    hashed_password VARCHAR(60) NOT NULL
);
